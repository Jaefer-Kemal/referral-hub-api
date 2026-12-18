#Build stage
FROM golang:1.25-alpine AS builder

#install build dependencies
RUN apk add --no-cache git build-base postgresql-dev ca-certificates

#set the working directory
WORKDIR /app

#copy the dependencies first
COPY go.mod go.sum ./

#download dependencies with proper retry
RUN for i in $(seq 1 3);do \
    go mod download && break || sleep 5; \
    done

#copy the source code
COPY . .

#Build the binary code and write the output on some directory
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s"  -o /app/main ./cmd/server
# Tools used by scripts/demo-start.sh to set up a fresh demo database
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/migrate ./cmd/migrate && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/icd10_loader ./scripts/icd10_loader && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/demoseed ./cmd/demoseed

#Run stage
FROM alpine:latest

WORKDIR /app

COPY --from=builder /app/main .

# Demo setup: psql for the empty-database check, plus the setup tools and data.
RUN apk add --no-cache postgresql-client ca-certificates tzdata
COPY --from=builder /app/migrate /app/icd10_loader /app/demoseed ./
COPY docs/ICDCODE10.csv ./docs/ICDCODE10.csv
COPY scripts/db_migration/schema_update_v11.sql ./scripts/db_migration/schema_update_v11.sql
COPY scripts/demo-timeline.sql ./scripts/demo-timeline.sql
COPY scripts/demo-refresh.sql ./scripts/demo-refresh.sql
COPY scripts/demo-start.sh ./demo-start.sh

# Production keeps running ./main directly; the demo (render.yaml) runs ./demo-start.sh.
CMD [ "./main" ]
