FROM python:3@sha256:05b4c03bc012030c217aa4bcdb7bcb67f24e99701bb3ec73b365d0dd0e1f4d2d

WORKDIR /app

COPY ./scripts/kube_exec.py ./
COPY ./requirements.txt ./
COPY ./entrypoint.sh /entrypoint.sh

RUN pip install --no-cache-dir -r requirements.txt

CMD ["/entrypoint.sh"]
