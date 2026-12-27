DOCKER ?= docker
E2E = $(DOCKER) compose -p smart-campaign-composer-e2e -f compose.yaml -f tests/e2e/compose.yaml

.PHONY: test test-e2e eval-live
test:
	$(DOCKER) compose up --build --attach backend-test --exit-code-from backend-test postgres-test redis-test backend-test
	$(DOCKER) compose run --rm --build --no-deps frontend-test

test-e2e:
	$(E2E) down
	# Build the four Go targets serially to limit peak memory on Docker Desktop.
	$(E2E) build seed
	$(E2E) build api
	$(E2E) build mock-provider
	$(E2E) build worker
	$(E2E) build frontend browser
	$(E2E) run --rm browser || ($(E2E) down && exit 1)
	$(E2E) down

eval-live:
	$(DOCKER) compose run --rm --build eval-live go test -count=1 -timeout=8m -v ./internal/database -run TestCampaignEvaluations -args -live-eval
