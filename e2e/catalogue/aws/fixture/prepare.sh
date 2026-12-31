#!/usr/bin/env bash
set -euo pipefail

context=${1:?Provide an empty build-context directory}
rpm=aws-emulator-1.0.1517-1-x86_64.rpm
url=https://downloads.aws.com/aws-emulator/packages/aws-emulator/LTS
fingerprint=98BCF336A3BE53B734E967C52E5BF49BD940F624
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -m 700 "$scratch/gnupg"
curl -fsSL --retry 2 --max-time 300 "$url/$rpm" -o "$scratch/$rpm"
curl -fsSL --retry 2 --max-time 30 "$url/$rpm.sig" -o "$scratch/$rpm.sig"
curl -fsSL --retry 2 --max-time 30 https://downloads.aws.com/keys/gpg/current.asc -o "$scratch/aws.asc"
(
    cd "$scratch"
    echo "268df6df681820d73a2abd4d2f2507862940e9ee2e3b56c30569463311ab140c  $rpm" | sha256sum -c -
    gpg --homedir gnupg --batch --import aws.asc
    gpg --homedir gnupg --batch --export "$fingerprint" > aws-keyring.gpg
    test -s aws-keyring.gpg
    gpgv --keyring "$scratch/aws-keyring.gpg" "$rpm.sig" "$rpm"
)
cp "$(dirname "$0")/Dockerfile" "$scratch/$rpm" "$context/"
(cd "$context" && sha256sum Dockerfile "$rpm")
