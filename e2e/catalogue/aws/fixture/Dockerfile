FROM public.ecr.aws/amazonlinux/amazonlinux@sha256:c75315cdc37e6442759c9a8f226a778b8cfaab8b7cf97d278173f69e940141eb
LABEL org.opencontainers.image.source="https://github.com/eumorphon/idapps"
RUN --network=none --mount=type=bind,source=aws-emulator-1.0.1517-1-x86_64.rpm,target=/tmp/emulator.rpm \
    echo '268df6df681820d73a2abd4d2f2507862940e9ee2e3b56c30569463311ab140c  /tmp/emulator.rpm' | sha256sum -c - \
    && rpm -i /tmp/emulator.rpm \
    && test "$(rpm -q aws-emulator)" = aws-emulator-1.0.1517-1.x86_64 \
    && mkdir -p /home/emulator/.aws/emulator \
    && chown -R 1000:1000 /home/emulator \
    && chmod 0755 /home/emulator /home/emulator/.aws \
    && chmod 0700 /home/emulator/.aws/emulator
USER 1000:1000
ENV HOME=/home/emulator EMULATOR_BIND_ADDRESS=0.0.0.0 EMULATOR_TELEMETRY=off
ENTRYPOINT ["aws-emulator"]
CMD ["--port", "9297", "--auth", "on", "--telemetry", "off"]
