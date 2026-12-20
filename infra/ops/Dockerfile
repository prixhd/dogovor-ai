# Operations image: database backups and the site monitor. Runs as an
# unprivileged user; the volumes it writes (/backups, /state) are created
# owned by that user.
FROM alpine:3.20
RUN apk upgrade --no-cache && apk add --no-cache bash curl coreutils tzdata postgresql16-client age rclone && \
    adduser -D -u 10001 ops && install -d -o ops -g ops /backups /state
ENV TZ=Europe/Moscow
COPY *.sh /ops/
COPY ledger/*.sql /ops/ledger/
RUN chmod +x /ops/*.sh
USER 10001
ENTRYPOINT ["/ops/entry.sh"]
