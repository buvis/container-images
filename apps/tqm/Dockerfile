FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS download

ARG VERSION
ARG TARGETARCH

WORKDIR /tmp

RUN apk add --no-cache curl tar \
 && base="https://github.com/autobrr/tqm/releases/download/v${VERSION}" \
 && file="tqm_${VERSION}_linux_${TARGETARCH}.tar.gz" \
 && curl -fsSLO "${base}/${file}" \
 && curl -fsSLO "${base}/tqm_${VERSION}_checksums.txt" \
 && grep " ${file}\$" "tqm_${VERSION}_checksums.txt" > tarball.sha256 \
 && sha256sum -c tarball.sha256 \
 && tar xzf "${file}" -C /tmp

FROM gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

ARG VERSION

COPY --from=download /tmp/tqm /usr/local/bin/tqm

ENTRYPOINT ["tqm"]

LABEL \
  org.opencontainers.image.title="tqm" \
  org.opencontainers.image.source="https://github.com/buvis/container-images/tree/main/apps/tqm" \
  org.opencontainers.image.version="${VERSION}"
