#!/usr/bin/env zsh

# JJ AWS Role Switcher
# Usage: aws-role
# Switches the active role using the session you're already logged into.
# Run aws-login first. ECR login is always attempted and skipped silently if unavailable.

# If you compile with go build -o awslogin, swap the line below for:
# awslogin --switch-role
go run main.go --switch-role

# Load the freshly assumed credentials from the JSON file and clean up
if [ -f "/tmp/aws-session.json" ]; then
    export AWS_ACCESS_KEY_ID=$(jq -r '.AccessKeyId' /tmp/aws-session.json)
    export AWS_SECRET_ACCESS_KEY=$(jq -r '.SecretAccessKey' /tmp/aws-session.json)
    export AWS_SESSION_TOKEN=$(jq -r '.SessionToken' /tmp/aws-session.json)
    export AWS_PROFILE=$(jq -r '.ProfileName' /tmp/aws-session.json)

    # Cleanup to not expose the credentials to the shell
    rm /tmp/aws-session.json
fi
