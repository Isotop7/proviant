package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Isotop7/proviant/errors"
	apiModel "github.com/Isotop7/proviant/models/api"
	"github.com/Isotop7/proviant/util"
	"golang.org/x/net/html"
)

// ImportedRecipeIngredient is one ingredient line of an imported draft: the
// name as the page wrote it and the portion the page called for. The portion
// is free text and is never converted, exactly like the portion of a saved
// recipe.
type ImportedRecipeIngredient struct {
	Name    string
	Portion string
}

// ImportedRecipe is the recipe a page carries, extracted for the editor. A
// draft links no product: an ingredient the page names is not a pack in the
// household's cupboard.
type ImportedRecipe struct {
	Name         string
	Description  string
	Instructions string
	Servings     int
	SourceURL    string
	ImageURL     string
	Ingredients  []ImportedRecipeIngredient
}

// ToAPIResponse projects the draft onto the wire shape.
func (r *ImportedRecipe) ToAPIResponse() apiModel.RecipeImportResponse {
	if r == nil {
		return apiModel.RecipeImportResponse{}
	}
	response := apiModel.RecipeImportResponse{
		Name:         r.Name,
		Description:  r.Description,
		Instructions: r.Instructions,
		Servings:     r.Servings,
		SourceURL:    r.SourceURL,
		ImageURL:     r.ImageURL,
		Ingredients:  make([]apiModel.RecipeImportIngredient, len(r.Ingredients)),
	}
	for i := range r.Ingredients {
		response.Ingredients[i] = apiModel.RecipeImportIngredient{
			Name:    r.Ingredients[i].Name,
			Portion: r.Ingredients[i].Portion,
		}
	}
	return response
}

// RecipeImporter fetches a recipe page and extracts the recipe it carries.
// The client is injected so the caller can hand in the transport that refuses
// requests to internal addresses.
type RecipeImporter struct {
	HTTPClient *http.Client
}

// NewRecipeImporter creates an importer that fetches with the given client.
// The client has to carry the guard that refuses internal addresses: an
// import is a fetch of a URL the member chose.
func NewRecipeImporter(client *http.Client) *RecipeImporter {
	return &RecipeImporter{HTTPClient: client}
}

// Import fetches the page at rawURL and returns the recipe it carries.
func (ri *RecipeImporter) Import(ctx context.Context, rawURL string) (*ImportedRecipe, error) {
	if ri.HTTPClient == nil {
		// The client carries the guard that refuses internal addresses, so an
		// importer without one is a wiring mistake, not an upstream failure.
		return nil, errors.ErrInternalServer
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, errors.ErrRecipeImportInvalidURL
	}
	request.Header.Set("Accept", "text/html,application/xhtml+xml")
	request.Header.Set("User-Agent", util.RecipeImportUserAgent)

	response, err := ri.HTTPClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, errors.ErrRecipeImportFetchFailed
	}
	if !isHTMLContentType(response.Header.Get(util.RequestHeaderContentType)) {
		return nil, errors.ErrRecipeImportNotHTML
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, util.RecipeImportMaxResponseBytes+1))
	if err != nil {
		return nil, errors.ErrRecipeImportFetchFailed
	}
	if len(body) > util.RecipeImportMaxResponseBytes {
		return nil, errors.ErrRecipeImportTooLarge
	}

	sourceURL := rawURL
	if response.Request != nil && response.Request.URL != nil {
		sourceURL = response.Request.URL.String()
	}
	return parseRecipeImportHTML(body, sourceURL)
}

// isHTMLContentType reports whether a content type names an HTML document.
func isHTMLContentType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return mediaType == "text/html" || mediaType == "application/xhtml+xml"
}

// parseRecipeImportHTML extracts the recipe a fetched page carries. A page
// without a schema.org recipe yields ErrRecipeImportNoRecipe: a half-guessed
// recipe would cost the user more to correct than to type.
func parseRecipeImportHTML(body []byte, sourceURL string) (*ImportedRecipe, error) {
	node, found := findRecipeNode(decodeJSONLDScripts(body))
	if !found {
		return nil, errors.ErrRecipeImportNoRecipe
	}

	steps := extractInstructionSteps(node["recipeInstructions"])
	return &ImportedRecipe{
		Name:         clampRunes(htmlToText(stringValue(node["name"])), util.RecipeImportMaxNameRunes),
		Description:  clampRunes(htmlToText(stringValue(node["description"])), util.RecipeImportMaxTextRunes),
		Instructions: clampRunes(strings.Join(steps, "\n"), util.RecipeImportMaxTextRunes),
		Servings:     extractServings(node),
		SourceURL:    sourceURLForDisplay(sourceURL),
		ImageURL:     extractImageURL(node["image"]),
		Ingredients:  extractIngredients(node),
	}, nil
}

// sourceURLForDisplay strips the credentials from a URL. The source URL is
// stored with the recipe and returned to every member of the household, so a
// URL that carries a password must not reach it. The fetch itself keeps the
// credentials: a page behind a basic auth is a page the member may read.
func sourceURLForDisplay(raw string) string {
	return sanitizeRecipeURL(util.StripURLCredentials(raw))
}

// decodeJSONLDScripts decodes the JSON-LD blocks of a page. A block that does
// not parse is skipped: a page can carry broken JSON-LD beside a valid one.
func decodeJSONLDScripts(body []byte) []any {
	var values []any
	for _, script := range extractJSONLDScripts(body) {
		var decoded any
		if err := json.Unmarshal([]byte(script), &decoded); err != nil {
			salvaged, ok := stripJSONLDComment(script)
			if !ok {
				continue
			}
			if retryErr := json.Unmarshal([]byte(salvaged), &decoded); retryErr != nil {
				continue
			}
		}
		values = append(values, decoded)
	}
	return values
}

// stripJSONLDComment removes the HTML comment some pages wrap their JSON-LD
// in ("<!-- … -->"). The wrapper makes the block invalid JSON, and the page
// still carries a recipe.
func stripJSONLDComment(script string) (string, bool) {
	trimmed := strings.TrimSpace(script)
	if !strings.HasPrefix(trimmed, "<!--") || !strings.HasSuffix(trimmed, "-->") {
		return "", false
	}
	return strings.TrimSuffix(strings.TrimPrefix(trimmed, "<!--"), "-->"), true
}

// extractJSONLDScripts returns the content of every JSON-LD script of a page.
func extractJSONLDScripts(body []byte) []string {
	tokenizer := html.NewTokenizer(bytes.NewReader(body))
	var scripts []string
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return scripts
		case html.StartTagToken:
			name, hasAttributes := tokenizer.TagName()
			if !hasAttributes || !bytes.EqualFold(name, []byte("script")) {
				continue
			}
			if !hasJSONLDType(tokenizer) {
				continue
			}
			// The tokenizer hands the raw content of a script as the token
			// that follows its start tag.
			if tokenizer.Next() != html.TextToken {
				continue
			}
			scripts = append(scripts, string(tokenizer.Text()))
		}
	}
}

// hasJSONLDType reports whether the attributes of the current start tag name
// a JSON-LD script.
func hasJSONLDType(tokenizer *html.Tokenizer) bool {
	isJSONLD := false
	for {
		key, value, moreAttributes := tokenizer.TagAttr()
		if bytes.EqualFold(key, []byte("type")) && isJSONLDMediaType(string(value)) {
			isJSONLD = true
		}
		if !moreAttributes {
			return isJSONLD
		}
	}
}

// isJSONLDMediaType reports whether a script type names JSON-LD. The type may
// carry parameters ("application/ld+json; charset=utf-8").
func isJSONLDMediaType(value string) bool {
	mediaType, _, _ := strings.Cut(strings.TrimSpace(value), ";")
	return strings.EqualFold(strings.TrimSpace(mediaType), "application/ld+json")
}

// findRecipeNode returns the schema.org recipe node of the decoded JSON-LD.
func findRecipeNode(values []any) (map[string]any, bool) {
	for _, value := range values {
		if node, found := findRecipeNodeIn(value); found {
			return node, true
		}
	}
	return nil, false
}

// findRecipeNodeIn walks a decoded JSON-LD value looking for a recipe node. A
// page may state the recipe as the document itself, as one entry of a list or
// as an entry of the graph of a wrapping document.
func findRecipeNodeIn(value any) (map[string]any, bool) {
	switch typed := value.(type) {
	case map[string]any:
		if isRecipeType(typed["@type"]) {
			return typed, true
		}
		for _, key := range []string{"@graph", "mainEntity"} {
			nested, ok := typed[key]
			if !ok {
				continue
			}
			if node, found := findRecipeNodeIn(nested); found {
				return node, true
			}
		}
	case []any:
		for _, entry := range typed {
			if node, found := findRecipeNodeIn(entry); found {
				return node, true
			}
		}
	}
	return nil, false
}

// isRecipeType reports whether the type of a JSON-LD node names a recipe.
func isRecipeType(value any) bool {
	switch typed := value.(type) {
	case string:
		return isRecipeTypeName(typed)
	case []any:
		for _, entry := range typed {
			if name, ok := entry.(string); ok && isRecipeTypeName(name) {
				return true
			}
		}
	}
	return false
}

// isRecipeTypeName reports whether a type name names a recipe, with or
// without the schema.org namespace.
func isRecipeTypeName(name string) bool {
	trimmed := strings.TrimSpace(name)
	if index := strings.LastIndex(trimmed, "/"); index >= 0 {
		trimmed = trimmed[index+1:]
	}
	return strings.EqualFold(trimmed, "Recipe")
}

// stringValue returns the text of a JSON-LD value, or an empty string when the
// value is not a string.
func stringValue(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

// extractInstructionSteps flattens the instructions of a node into the steps
// of the recipe. A page may state them as one text, as a list of texts, as a
// list of steps or as sections of steps.
func extractInstructionSteps(value any) []string {
	switch typed := value.(type) {
	case string:
		return splitInstructionText(typed)
	case []any:
		var steps []string
		for _, entry := range typed {
			steps = append(steps, extractInstructionSteps(entry)...)
		}
		return steps
	case map[string]any:
		if text := stringValue(typed["text"]); text != "" {
			return splitInstructionText(text)
		}
		steps := extractInstructionSteps(typed["itemListElement"])
		name := htmlToText(stringValue(typed["name"]))
		if name == "" {
			return steps
		}
		return append([]string{name}, steps...)
	}
	return nil
}

// splitInstructionText splits a block of instruction text into its lines.
func splitInstructionText(text string) []string {
	var steps []string
	for line := range strings.SplitSeq(htmlToText(text), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			steps = append(steps, trimmed)
		}
	}
	return steps
}

// extractServings reads the number of servings a node states.
func extractServings(node map[string]any) int {
	for _, key := range []string{"recipeYield", "recipeServings"} {
		if servings, ok := servingsFromValue(node[key]); ok {
			return min(servings, util.RecipeImportMaxServings)
		}
	}
	return 0
}

// servingsFromValue reads the servings of a JSON-LD value.
func servingsFromValue(value any) (int, bool) {
	switch typed := value.(type) {
	case float64:
		return max(int(typed), 0), true
	case string:
		return leadingInt(typed)
	case []any:
		for _, entry := range typed {
			if servings, ok := servingsFromValue(entry); ok {
				return servings, true
			}
		}
	}
	return 0, false
}

// leadingInt reads the integer a text starts with ("4 servings" is 4).
func leadingInt(text string) (int, bool) {
	trimmed := strings.TrimSpace(text)
	end := 0
	for end < len(trimmed) && trimmed[end] >= '0' && trimmed[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	value, err := strconv.Atoi(trimmed[:end])
	if err != nil {
		return 0, false
	}
	return value, true
}

// extractImageURL returns the first usable image URL of a node. The URL comes
// from a page the server does not control, so it is sanitised like every other
// URL a provider hands over.
func extractImageURL(value any) string {
	switch typed := value.(type) {
	case string:
		return sanitizeRecipeURL(typed)
	case []any:
		for _, entry := range typed {
			if url := extractImageURL(entry); url != "" {
				return url
			}
		}
	case map[string]any:
		return sanitizeRecipeURL(stringValue(typed["url"]))
	}
	return ""
}

// extractIngredients reads the ingredient lines of a node and splits every
// line into a name and a portion.
func extractIngredients(node map[string]any) []ImportedRecipeIngredient {
	lines := ingredientLines(node)
	ingredients := make([]ImportedRecipeIngredient, 0, len(lines))
	for _, line := range lines {
		name, portion := splitIngredientLine(line)
		if name == "" {
			continue
		}
		ingredients = append(ingredients, ImportedRecipeIngredient{
			Name:    clampRunes(name, util.RecipeImportMaxNameRunes),
			Portion: clampRunes(portion, util.RecipeImportMaxPortionRunes),
		})
		if len(ingredients) == util.RecipeImportMaxIngredients {
			break
		}
	}
	return ingredients
}

// ingredientLines returns the raw ingredient lines of a node.
func ingredientLines(node map[string]any) []string {
	value, ok := node["recipeIngredient"]
	if !ok {
		value, ok = node["ingredients"]
	}
	if !ok {
		return nil
	}
	switch typed := value.(type) {
	case string:
		return []string{typed}
	case []any:
		lines := make([]string, 0, len(typed))
		for _, entry := range typed {
			switch item := entry.(type) {
			case string:
				lines = append(lines, item)
			case map[string]any:
				if text := stringValue(item["name"]); text != "" {
					lines = append(lines, text)
				}
			}
		}
		return lines
	}
	return nil
}

// importQuantityTokens are the measures an ingredient line may carry in front
// of its name that the shared list does not name. They are import-only: the
// shared list also decides which products a recipe links and therefore what a
// cooked recipe consumes, and widening it there would change that.
var importQuantityTokens = map[string]bool{
	"el": true, "tl": true, "esslöffel": true, "teelöffel": true, "messlöffel": true,
	"prise": true, "prisen": true, "handvoll": true, "spritzer": true, "schuss": true,
	"stück": true, "stücke": true, "stk": true, "zehe": true, "zehen": true,
	"bund": true, "bunde": true, "dose": true, "dosen": true, "glas": true, "gläser": true,
	"packung": true, "packungen": true, "pck": true, "beutel": true,
	"tasse": true, "tassen": true, "becher": true,
}

// importDroppedTokens are the words an ingredient line may carry in front of
// its quantity without naming a food. They are dropped instead of read as a
// quantity, so "ca. 200 g flour" names the flour and not the "ca.".
var importDroppedTokens = map[string]bool{
	"of": true, "von": true, "ca": true, "ca.": true, "about": true, "approx": true,
	"approximately": true, "etwa": true, "zirka": true, "roughly": true,
}

// importFractionRunes are the vulgar fractions a recipe may use instead of a
// decimal number.
var importFractionRunes = map[string]bool{
	"¼": true, "½": true, "¾": true, "⅐": true, "⅑": true, "⅒": true,
	"⅓": true, "⅔": true, "⅕": true, "⅖": true, "⅗": true, "⅘": true,
}

// splitIngredientLine splits a raw ingredient line into the name of the
// ingredient and the portion the page called for. The wording of the source
// survives: only the leading quantity run moves into the portion.
func splitIngredientLine(raw string) (name string, portion string) {
	fields := strings.Fields(raw)
	var portionFields []string
	for len(fields) > 0 {
		token := fields[0]
		if importDroppedTokens[strings.ToLower(token)] {
			fields = fields[1:]
			continue
		}
		if !isImportQuantityToken(token) {
			break
		}
		portionFields = append(portionFields, token)
		fields = fields[1:]
	}
	return strings.Join(fields, " "), strings.Join(portionFields, " ")
}

// isImportQuantityToken reports whether a token of an ingredient line names a
// quantity, a measure or a filler that precedes the food.
func isImportQuantityToken(token string) bool {
	lowered := strings.ToLower(token)
	if importQuantityTokens[lowered] || importFractionRunes[token] {
		return true
	}
	// A fraction glued to its unit ("½tsp") names a quantity as well.
	if first, size := utf8.DecodeRuneInString(token); size > 0 && importFractionRunes[string(first)] {
		return true
	}
	return isIngredientQuantityToken(lowered)
}

// htmlToText turns a fragment of HTML into plain text: tags end a line,
// entities are decoded and the remaining whitespace is collapsed.
func htmlToText(raw string) string {
	if raw == "" {
		return ""
	}
	if !strings.ContainsAny(raw, "<&") {
		return collapseWhitespace(raw)
	}

	tokenizer := html.NewTokenizer(strings.NewReader(raw))
	var builder strings.Builder
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return collapseWhitespace(builder.String())
		case html.TextToken:
			builder.WriteString(html.UnescapeString(string(tokenizer.Text())))
		case html.StartTagToken, html.SelfClosingTagToken:
			writeTagSeparator(&builder, tokenizer.TagName)
		case html.EndTagToken:
			writeTagSeparator(&builder, tokenizer.TagName)
		}
	}
}

// writeTagSeparator writes the separator a tag puts between two texts.
func writeTagSeparator(builder *strings.Builder, tagName func() ([]byte, bool)) {
	name, hasAttributes := tagName()
	if !hasAttributes {
		return
	}
	if isBlockTag(name) {
		builder.WriteString("\n")
		return
	}
	builder.WriteString(" ")
}

// isBlockTag reports whether a tag ends a line of plain text.
func isBlockTag(name []byte) bool {
	switch strings.ToLower(string(name)) {
	case "p", "div", "br", "li", "ul", "ol", "tr", "td", "th", "h1", "h2", "h3", "h4", "h5", "h6",
		"section", "article", "header", "footer", "blockquote", "pre":
		return true
	}
	return false
}

// collapseWhitespace trims every line of a text and drops the empty ones.
func collapseWhitespace(raw string) string {
	lines := strings.Split(raw, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.Join(strings.Fields(line), " ")
		if trimmed != "" {
			kept = append(kept, trimmed)
		}
	}
	return strings.Join(kept, "\n")
}

// clampRunes shortens a text to at most limit runes without splitting a rune.
func clampRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	count := 0
	for index := range text {
		if count == limit {
			return text[:index]
		}
		count++
	}
	return text
}
