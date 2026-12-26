# The executable is compiled before this step (`make image`), so building the image only
# copies one file.
FROM gcr.io/distroless/static-debian12:nonroot
COPY bin/open-lms /open-lms
# Uploaded files, unless S3 is configured. The copied folder makes new volumes writable for
# the user that the program runs as.
COPY --chown=nonroot:nonroot deploy/data /data
ENV STORAGE_DIR=/data
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/open-lms"]
CMD ["serve"]
