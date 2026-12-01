FROM golang:1.27.4-alpine AS build

WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/target-app .

FROM scratch

COPY --from=build /out/target-app /target-app

ENTRYPOINT ["/target-app"]
