FROM scratch
COPY usr/ /usr/
ENV HOME=/work PUL_PACKS_DIR=/usr/share/pul/pul-integrations
WORKDIR /work
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD ["/usr/bin/pul", "status"]
ENTRYPOINT ["/usr/bin/pul"]
