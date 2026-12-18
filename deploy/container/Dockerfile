FROM eclipse-temurin:17.0.16_8-jre-jammy
COPY bugflow-webproxy /usr/local/bin/bugflow-webproxy
COPY entrypoint.sh /usr/local/bin/bugflow-entrypoint
RUN chmod +x /usr/local/bin/bugflow-webproxy /usr/local/bin/bugflow-entrypoint
ENTRYPOINT ["/usr/local/bin/bugflow-entrypoint"]
