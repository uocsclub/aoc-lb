# Quick overview

This is an app to host a private advent of code leaderboard with custom language modifiers

This app is built in go using gofiber, tailwind, htmx and templ

# Configuration

Look through the provided `example.yml` file and update it for your needs

The app will load it from `./config.yml` so make sure that exists

Also you can't leave stuff blank

# Dev
For development purposes, simply run `make` and it will run on port 7070 (yes, not 7071)

# For prod deployment

There is a Dockerfile which contains the prod build, just deploy that using whatever way you want

# Scripts

**./create_migration.sh**

Takes in 1 arg that is the name of the migration, and it creates an up and down migration in ./migrations

# License

This project is provided under the GPLv3 license

# LLM disclosure

This project is human made with no LLM interference
