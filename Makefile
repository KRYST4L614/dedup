.PHONY: build clear

build:
	go build -o bin/dedup.exe ./cmd/dedup

clear:
	docker compose exec -T mongodb mongosh --quiet --eval 'db.getSiblingDB("sabd").dropDatabase()'
	rm -rf ./data
