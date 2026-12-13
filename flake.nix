{
  description = "Reach WireGuard at home through a full-cone NAT";

  inputs = {
    nixpkgs.url = "github:nixos/nixpkgs/nixpkgs-unstable";
    flake-utils.url = "github:numtide/flake-utils/main";
  };

  outputs = { nixpkgs, flake-utils, ... }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = import nixpkgs {
          inherit system;
          overlays = [
            (final: _: {
              natt = final.buildGoModule {
                pname = "natt";
                version = "0.0.1";
                src = final.lib.sourceByRegex ./. [
                  "go.mod"
                  "go.sum"
                  "cmd"
                  "cmd/.*"
                  "internal"
                  "internal/.*"
                ];
                subPackages = [ "cmd/natts" ];
                vendorHash = "sha256-gzl3wKpAFrrpWX4Tq6I/8aIxZ4z/O1Z2Dhc5As1yy6U=";
                proxyVendor = true;
                env.CGO_ENABLED = 0;
              };
            })
          ];
        };
        # For android/. The SDK is unfree, so it stays out of pkgs.
        androidPkgs = import nixpkgs {
          inherit system;
          config = { allowUnfree = true; android_sdk.accept_license = true; };
        };
        androidSdk = (androidPkgs.androidenv.composeAndroidPackages {
          platformVersions = [ "36" ];
          buildToolsVersions = [ "37.0.0" ];
        }).androidsdk;
        androidShell = androidPkgs.mkShell {
          packages = [ androidSdk androidPkgs.gradle_9 androidPkgs.jdk17 ];
          JAVA_HOME = androidPkgs.jdk17.home;
          ANDROID_HOME = "${androidSdk}/libexec/android-sdk";
          # Gradle's own aapt2 is not built for NixOS.
          GRADLE_OPTS = "-Dorg.gradle.project.android.aapt2FromMavenOverride=${androidSdk}/libexec/android-sdk/build-tools/37.0.0/aapt2";
          shellHook = ''
            # Holds the signing key: an update must be signed with the same one.
            export ANDROID_USER_HOME="$(git rev-parse --show-toplevel)/android/.android"
            mkdir -p "$ANDROID_USER_HOME"
          '';
        };
        shell = pkgs.mkShell {
          packages = [
            pkgs.go
            pkgs.gopls
            pkgs.gotools
          ];
          shellHook = ''
            export GOMODCACHE=$PWD/.gomodcache
            mkdir -p $GOMODCACHE
          '';
        };
      in
      {
        packages = {
          default = pkgs.natt;
          arm64 = pkgs.pkgsCross.aarch64-multiplatform.natt;
        };
        devShells.default = shell;
        devShells.android = androidShell;
      }
    );
}
