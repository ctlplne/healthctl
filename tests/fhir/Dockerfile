FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e
RUN apt-get update && apt-get install -y --no-install-recommends python3 python3-jsonschema && rm -rf /var/lib/apt/lists/*
COPY tests/fhir /validator
USER 65532:65532
ENTRYPOINT ["python3","/validator/check.py"]
