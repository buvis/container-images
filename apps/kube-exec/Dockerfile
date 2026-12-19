FROM python:3@sha256:2d4fa0a0c2515ae59ee92e755ccb879b7ad866facc480982ba09fd08865ff1c6

WORKDIR /app

COPY ./scripts/kube_exec.py ./
COPY ./requirements.txt ./
COPY ./entrypoint.sh /entrypoint.sh

RUN pip install --no-cache-dir -r requirements.txt

CMD ["/entrypoint.sh"]
