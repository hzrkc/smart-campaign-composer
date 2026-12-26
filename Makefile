DOCKER ?= docker

.PHONY: test
test:
	$(DOCKER) compose run --rm --build --no-deps backend-test
	$(DOCKER) compose run --rm --build --no-deps frontend-test
