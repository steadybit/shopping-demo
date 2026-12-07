build:
	go build -o gateway .

test:
	go test ./...

run:
	STATIC_DIR=../shopping-ui/build go run .

# The image needs the repository root as build context, for the shopping UI.
docker-build:
	docker build -f Dockerfile -t gateway-go ..

docker-run:
	docker run -p 8080:8080 gateway-go

## licenses-report: generate a report of all licenses
.PHONY: licenses-report
licenses-report:
ifeq ($(SKIP_LICENSES_REPORT), true)
	@echo "Skipping licenses report"
	rm -rf ./licenses && mkdir -p ./licenses
else
	@echo "Generating licenses report"
	rm -rf ./licenses
	go run github.com/google/go-licenses@v1.6.0 save . --save_path ./licenses
	go run github.com/google/go-licenses@v1.6.0 report . > ./licenses/THIRD-PARTY.csv
	cp LICENSE ./licenses/LICENSE.txt
endif
