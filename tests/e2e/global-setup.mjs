// Playwright loads a global hook from a file path and wants a single default
// export, so the hook server.mjs owns is re-exported from here.
import { globalSetup } from './server.mjs';

export default globalSetup;
