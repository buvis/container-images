FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
  tmux \
  util-linux \
  git \
  curl \
  ca-certificates \
  openssh-server \
  && rm -rf /var/lib/apt/lists/*
ENV LANG=C.UTF-8
ENV LC_ALL=C.UTF-8
ENV TERM=xterm-256color
COPY entrypoint.sh /entrypoint.sh
COPY lib.sh /lib.sh
COPY koolna-markers.env /koolna-markers.env
COPY koolna-attach.sh /usr/local/bin/koolna-attach
RUN chmod +x /entrypoint.sh
ENTRYPOINT ["/entrypoint.sh"]
