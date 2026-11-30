# Operations image: database backups and the site monitor.
FROM alpine:3.20
RUN apk upgrade --no-cache && apk add --no-cache bash curl coreutils tzdata postgresql16-client age rclone
ENV TZ=Europe/Moscow
COPY *.sh /ops/
RUN chmod +x /ops/*.sh
ENTRYPOINT ["/ops/entry.sh"]
