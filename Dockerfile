# The executable is compiled before this step (`make image`), so building the image only
# copies one file.
FROM gcr.io/distroless/static-debian12:nonroot
COPY bin/open-lms /open-lms
EXPOSE 8080
ENTRYPOINT ["/open-lms"]
CMD ["serve"]
