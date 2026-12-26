DOCKER ?= docker

.PHONY: test eval-live
test:
	$(DOCKER) compose up --build --attach backend-test --exit-code-from backend-test postgres-test redis-test backend-test
	$(DOCKER) compose run --rm --build --no-deps frontend-test

eval-live:
	$(DOCKER) compose run --rm --build eval-live go test -count=1 -timeout=8m -v ./internal/database -run TestCampaignEvaluations -args -live-eval
