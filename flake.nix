{
  description = "Rex workspace primitives and rws CLI";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
  };

  outputs =
    {
      self,
      nixpkgs,
    }:
    let
      systems = [
        "aarch64-darwin"
        "x86_64-darwin"
        "x86_64-linux"
        "aarch64-linux"
      ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
    in
    {
      packages = forAllSystems (
        system:
        let
          pkgs = import nixpkgs { inherit system; };
          rws = pkgs.buildGoModule {
            pname = "rws";
            version = "0.1.0";
            src = self;
            subPackages = [ "cmd/rws" ];
            vendorHash = "sha256-5/xeGFMbd/eXbcXqUoW8crgnL1BeDd9Vb+Yd3SWt3PE=";
            meta = {
              description = "Rex workspace manager for sessions, worktrees, agents and popups";
              mainProgram = "rws";
            };
          };
        in
        {
          inherit rws;
          default = rws;
        }
      );
    };
}
