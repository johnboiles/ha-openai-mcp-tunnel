ARG APP=scratch
FROM ${APP} AS production
FROM python:3.13-alpine@sha256:b47659d21a60135f52f162f9a9234784dcef99bdbaf6cd57c8486bfd0eddb29d
COPY --from=production /tunnel-client-runtime /tunnel-client-runtime
COPY --from=production /supervisor /supervisor
COPY smoke.py /smoke.py
ENTRYPOINT ["python3", "-B", "/smoke.py"]
