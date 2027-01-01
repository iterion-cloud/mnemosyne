FROM golang:1.26-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0 AS deps
ADD --checksum=sha256:4241d43395d74f229b232e3dd2e71a693013db96d4924010cf403ee93119b423 https://github.com/apple/foundationdb/releases/download/7.3.63/foundationdb-clients_7.3.63-1_amd64.deb /download/client.deb
RUN dpkg-deb -x /download/client.deb /opt/fdb
ENV CGO_CFLAGS=-I/opt/fdb/usr/include CGO_LDFLAGS=-L/opt/fdb/usr/lib LD_LIBRARY_PATH=/opt/fdb/usr/lib
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
FROM deps AS build
COPY . .
RUN go build -o /bin/mnemosyne ./cmd/mnemosyne && go build -o /bin/mnemo-ref ./cmd/mnemo-ref && go test -race -c -o /bin/check .
FROM build AS tests
USER 65534:65534
ENTRYPOINT ["/bin/check", "-test.v", "-test.count=10"]
FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
COPY --from=build /opt/fdb/usr/lib/libfdb_c.so /usr/lib/
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /bin/mnemosyne /usr/local/bin/mnemosyne
USER 65534:65534
ENTRYPOINT ["/usr/local/bin/mnemosyne"]
