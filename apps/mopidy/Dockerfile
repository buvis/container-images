# hadolint ignore=DL3007
FROM ghcr.io/buvis/debian-slim:latest@sha256:aad56c31d3ff0d874a49d4801dfa88e4206b8fdb0e64555e6c82661d45757a96

ARG VERSION

USER root

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

ENV HOME=/app

# Add Mopidy to sources
# hadolint ignore=DL3008,DL3015,SC2086
RUN \
  apt-get update \
  && apt-get install -y apt-transport-https \
  && apt-get update \
  && apt-get install -y --no-install-recommends \
  ca-certificates \
  wget \
  gnupg2 \
  && mkdir -p /etc/apt/keyrings \
  && wget -q -O /etc/apt/keyrings/mopidy-archive-keyring.gpg https://apt.mopidy.com/mopidy.gpg \
  && wget -q -O /etc/apt/sources.list.d/mopidy.list https://apt.mopidy.com/trixie.list \
  && apt-get purge -y wget \
  && apt-get update \
  && apt-get autoremove -y \
  && apt-get clean -y \
  && rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/* ~/.cache

# Install codecs
# hadolint ignore=DL3008,DL3015,SC2086
RUN \
  apt-get update \
  && apt-get install -y --no-install-recommends \
  gstreamer1.0-alsa \
  gstreamer1.0-pulseaudio \
  gstreamer1.0-plugins-base \
  gstreamer1.0-plugins-bad \
  gstreamer1.0-plugins-good \
  gstreamer1.0-plugins-ugly \
  gstreamer1.0-libav \
  && apt-get autoremove -y \
  && apt-get clean -y \
  && rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/* ~/.cache

# Install Mopidy
# renovate: datasource=deb depName=mopidy versioning=deb registryUrl=https://apt.mopidy.com?suite=trixie&components=main&binaryArch=amd64
ARG MOPIDY_VERSION=4.0.5-1
# hadolint ignore=DL3008,DL3015,SC2086
RUN \
  apt-get update \
  && apt-get install -y --no-install-recommends \
  mopidy=${MOPIDY_VERSION} \
  python3-full \
  python3-pip \
  python3-setuptools \
  && apt-get autoremove -y \
  && apt-get clean -y \
  && rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/* ~/.cache \
  && update-ca-certificates -f \
  && chown -R kah:audio /app \
  && chmod -R u=rwX,go=rX /app \
  && chown -R kah:audio /media \
  && chmod -R u=rwX,go=rX /media \
  && usermod -G audio kah \
  && printf "umask %d" "${UMASK}" >> /etc/bash.bashrc

# Patch scan.py for GStreamer 1.25-1.26.2 StructureWrapper compat (remove when GStreamer >= 1.26.3 or Mopidy >= 4.0)
COPY ./patches/fix-gstreamer-structurewrapper.py /tmp/fix-gstreamer-structurewrapper.py
RUN python3 /tmp/fix-gstreamer-structurewrapper.py && rm /tmp/fix-gstreamer-structurewrapper.py

# Install Mopidy extensions
# pip resolves against the apt-installed Mopidy/pygobject/... and only adds what is
# missing. Do NOT add --ignore-installed: it makes pip reinstall Mopidy and pygobject
# from PyPI (pygobject has no wheel and no compiler is present, so the build fails, and
# a PyPI Mopidy would shadow the patched scan.py). If pip ever needs to *replace* an
# apt-owned package it fails with "uninstall-no-record-file" -- fix that by pinning the
# offending dependency in requirements.txt, not by shadowing apt.
COPY ./requirements.txt /tmp/requirements.txt
RUN \
  python3 -m pip install --no-cache-dir --break-system-packages -r /tmp/requirements.txt \
  && rm /tmp/requirements.txt

# Switch to app directory
WORKDIR "/app"

# Switch to kah user
USER kah

# Open the ports
EXPOSE 6680 6600

# Create volumes
VOLUME ["/app", "/config", "/media"]

# Copy the configuration and scripts
COPY --chown=kah:audio ./config/mopidy.conf /config/mopidy.conf
COPY --chown=kah:audio ./shim/scan-local.sh /shim/scan-local.sh
COPY --chown=kah:audio ./entrypoint.sh /entrypoint.sh

# Start Mopidy
CMD ["/entrypoint.sh"]

LABEL \
  org.opencontainers.image.title="Mopidy" \
  org.opencontainers.image.source="https://github.com/buvis/container-images/tree/main/apps/mopidy" \
  org.opencontainers.image.version="${VERSION}"
