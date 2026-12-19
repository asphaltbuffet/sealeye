{
  description = "sealeye - a Go library for building command-line tools";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable-small";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = {
    nixpkgs,
    flake-utils,
    ...
  }:
    flake-utils.lib.eachDefaultSystem (
      system: let
        pkgs = import nixpkgs {inherit system;};
      in {
        formatter = pkgs.alejandra;

        devShells.default = pkgs.mkShell {
          packages = with pkgs; [
            go
            gopls
            golangci-lint
            gotestsum
            govulncheck
            just
            changie
            actionlint
            shellcheck # actionlint uses it too
            alejandra
            jujutsu
            jjui
            gh
            ripgrep
            fd
            sd
            ttyd # vhs needs it
            vhs
            # completion and man pages are tested with these
            bashInteractive
            fish
            mandoc
            zsh
            nixd
          ];
        };
      }
    );
}
