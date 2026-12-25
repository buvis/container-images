FROM alpine/git@sha256:9715cfe170c5ace9f686bf65e325bca30296b8ad7ba20a910e4db2df17a224d5

COPY clone.sh /clone.sh
COPY bootstrap.sh /bootstrap.sh
COPY koolna-markers.env /koolna-markers.env
RUN chmod +x /clone.sh /bootstrap.sh

ENTRYPOINT ["/clone.sh"]
