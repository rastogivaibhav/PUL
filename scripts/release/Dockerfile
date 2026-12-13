FROM scratch
COPY usr/ /usr/
ENV HOME=/work PUL_PACKS_DIR=/usr/share/pul/pul-integrations
WORKDIR /work
USER 65532:65532
ENTRYPOINT ["/usr/bin/pul"]
