{
  description = "GameOfTodo development shell for the OpenTodo server and web app";
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/3457b69ac4aba6d9ea9a743370af160fb502db29";

  outputs = { nixpkgs, ... }: {
    devShells = nixpkgs.lib.genAttrs [ "x86_64-linux" "aarch64-linux" ] (system:
      let
        pkgs = import nixpkgs { inherit system; };
        nodeArchives = {
          x86_64-linux = {
            arch = "x64";
            sha256 = "4f2b175a6d53a5c617a80dba2676238a0688cef28c6da4eba35c7d844e66fcfb";
          };
          aarch64-linux = {
            arch = "arm64";
            sha256 = "6e51a2ada00f0011cc266f65d98922b403d7ad88f809ca2aa615a5fe1ce6e86c";
          };
        };
        nodeArchive = nodeArchives.${system};
        # The upstream theme vectors require the official Node compression build.
        node = pkgs.stdenv.mkDerivation rec {
          pname = "opentodo-nodejs";
          version = "24.22.3";
          src = pkgs.fetchurl {
            url = "https://nodejs.org/dist/v${version}/node-v${version}-linux-${nodeArchive.arch}.tar.xz";
            inherit (nodeArchive) sha256;
          };
          nativeBuildInputs = [ pkgs.autoPatchelfHook ];
          buildInputs = [ pkgs.stdenv.cc.cc.lib ];
          dontBuild = true;
          installPhase = ''
            runHook preInstall
            mkdir -p "$out"
            cp -a . "$out/"
            runHook postInstall
          '';
        };
      in {
        default = pkgs.mkShell {
          packages = with pkgs; [ go node gnumake gcc git curl jq python3 ];
          # The exact Go compiler is selected by the upstream go.mod toolchain line.
          GOTOOLCHAIN = "auto";
        };
      });
  };
}
