FROM alpine:3.21
RUN apk add --no-cache dovecot dovecot-lmtpd postfix postfix-pcre ca-certificates python3 openssl curl \
    && addgroup -g 5000 smailbox && adduser -D -H -u 5000 -G smailbox smailbox \
    && mkdir -p /var/mail/vhosts /run/dovecot /var/spool/postfix/private \
    && chown -R smailbox:smailbox /var/mail/vhosts
COPY dovecot.conf /etc/dovecot/dovecot.conf
COPY users /etc/dovecot/users
COPY main.cf /etc/postfix/main.cf
COPY recipients /etc/postfix/recipients
COPY master.cf /etc/postfix/master.cf
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
EXPOSE 25 143 465 587 993
ENTRYPOINT ["/entrypoint.sh"]
