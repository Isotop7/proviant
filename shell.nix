{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  packages = with pkgs; [
    # Go 1.27 (from src/go.mod)
    go_1_27

    # Node.js 24 (from .nvmrc and package.json engines: >=24.15.0 <25)
    nodejs_24

    # Python 3 (for scripts/*.py)
    python3

    # ImageMagick (magick command for icon resizing in Taskfile)
    imagemagick

    # C compiler for CGO (go-sqlite3 dependency)
    gcc
    pkg-config

    # Base utilities
    bash
    git
    gnumake
    gnused
    gnugrep
    gnutar
    gzip
  ];

  shellHook = ''
    echo "Proviant dev shell loaded."
    echo "  Go:     $(go version)"
    echo "  Node:   $(node --version)"
    echo "  Python: $(python3 --version)"
    echo "  ImageMagick: $(magick --version | head -1)"
  '';
}
