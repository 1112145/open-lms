# The converter for videos: the same program as in the other image, together with ffmpeg.
FROM alpine:3.24
RUN apk add --no-cache ffmpeg
COPY bin/open-lms /open-lms
USER nobody
EXPOSE 8080
ENTRYPOINT ["/open-lms", "video"]
