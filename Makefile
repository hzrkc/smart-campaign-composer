DOCKER ?= docker

.PHONY: test
test:
	$(DOCKER) compose up --build --attach backend-test --exit-code-from backend-test postgres-test redis-test backend-test
	$(DOCKER) compose run --rm --build --no-deps frontend-test
