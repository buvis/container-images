FROM alpine/git@sha256:6b1d697616ee661cada7b2eb3e46202087ccb6aa14cdee2b316b3cf0f2930d06

COPY clone.sh /clone.sh
COPY bootstrap.sh /bootstrap.sh
COPY koolna-markers.env /koolna-markers.env
RUN chmod +x /clone.sh /bootstrap.sh

ENTRYPOINT ["/clone.sh"]
