#!/usr/bin/env bash
# Generate a single-test root and leaf in a private temp directory. No system trust edits.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
if [[ -n ${JAVA_HOME:-} ]]; then export PATH="$JAVA_HOME/bin:$PATH"; fi
umask 077
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
javac --release 8 -Xlint:-options -encoding UTF-8 -d "$work" -sourcepath app/src/main/java tests/HttpsFixture.java
cd "$work"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 1 \
  -subj '/CN=zRelay local test root' -addext 'basicConstraints=critical,CA:TRUE' \
  -addext 'keyUsage=critical,keyCertSign' -keyout root.key -out root.pem
openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
  -subj '/CN=ok.invalid' -keyout origin.key -out origin.csr
printf '%s\n' 'basicConstraints=critical,CA:FALSE' 'extendedKeyUsage=serverAuth' \
  'subjectAltName=DNS:ok.invalid' > leaf.ext
openssl x509 -req -in origin.csr -CA root.pem -CAkey root.key -set_serial 2 \
  -days 1 -extfile leaf.ext -out origin.pem
openssl pkcs12 -export -inkey origin.key -in origin.pem -certfile root.pem \
  -out origin.p12 -passout pass:loopback
java -Djavax.net.ssl.keyStore=origin.p12 -Djavax.net.ssl.keyStoreType=PKCS12 \
  -Djavax.net.ssl.keyStorePassword=loopback -cp . ai.twolab.relay.HttpsFixture
