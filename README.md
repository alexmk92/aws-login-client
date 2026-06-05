# AWS Login

Secure AWS login with MFA support and 1Password integration.

## Features

- 🔐 Manual MFA or 1Password CLI authentication
- 🎨 Modern terminal UI
- 🚀 Automatic ECR login
- 🐚 Zsh shell integration

## Setup

1. **Build**: `go mod tidy && go build -o aws_login`
2. **Move**: `mv aws_login /usr/local/bin` (or add to your path)
3. **Exec**: `chmod +x /usr/local/bin/aws_login`
4. **Add to `~/.zshrc`**:

```bash
aws-login() {
    awslogin $1

    if [ -f "/tmp/aws-session.json" ]; then
        export AWS_PROFILE=$(jq -r '.ProfileName' /tmp/aws-session.json)
        export AWS_ACCESS_KEY_ID=$(jq -r '.AccessKeyId' /tmp/aws-session.json)
        export AWS_SECRET_ACCESS_KEY=$(jq -r '.SecretAccessKey' /tmp/aws-session.json)
        export AWS_SESSION_TOKEN=$(jq -r '.SessionToken' /tmp/aws-session.json)
        rm /tmp/aws-session.json
    fi
}
```

3. **Configure AWS profiles** in `~/.aws/credentials`:
```ini
[profile-name]
aws_access_key_id = YOUR_ACCESS_KEY
aws_secret_access_key = YOUR_SECRET_KEY
mfa_serial = arn:aws:iam::ACCOUNT:mfa/USERNAME
aws_account_id = 000000000000
assumable_role_id = arn:aws:iam::ACCOUNT:role/ROLE_NAME
vault_key = AWS MFA profile-name
```

At a minimum, you must ensure that a profile is configured with `aws_access_key_id`, `aws_secret_access_key` and `mfa_serial` in order for it to appear as a selectable profile in the list.

You can choose to define an entity which only specifies an `assumable_role_id`, allowing your privileged account to try and act through it, i.e.

```ini
[profile-name]
aws_access_key_id = YOUR_ACCESS_KEY
aws_secret_access_key = YOUR_SECRET_KEY
mfa_serial = arn:aws:iam::ACCOUNT:mfa/USERNAME
aws_account_id = 000000000000
assumable_role_id = arn:aws:iam::ACCOUNT:role/ROLE_NAME
vault_key = AWS MFA profile-name

[int]
assumable_role_id = arn:aws:iam:ACCOUNT:role/ROLE_NAME
```

In this setup, the only option from the profile selection prompt would be `prd` and when selecting `prd` it would ask you if you wanted to assume_role as `int` or continue as `prd`.

**Optional fields:**
- `vault_key`: 1Password vault item name for automatic MFA retrieval
- `assumable_role_id`: IAM role ARN for cross-account access

## Usage

```bash
aws-login attempt-ecr-login
```

## Switching roles

Once you're logged in you can switch identity without re-authenticating — no MFA
is required.

```bash
aws-role
```

At login, your **base session** (the profile you logged in with, e.g. `prd`) is
captured and stored securely so it can be reused later. `aws-role` then lets you
switch between:

- your **base login profile** (switching to it restores those credentials), and
- any profile with an `assumable_role_id`.

Roles are always assumed **from the base session**, not from whichever role is
currently active — so switching works in both directions (`prd → int → prd`) and
doesn't rely on brittle role chaining.

The set of targets is the above, minus the identity you're currently in:

- **0 others** → nothing to do, it tells you and exits.
- **1 other** → toggles straight into it.
- **2+ others** → prompts you to choose.

**Where the base session is stored:** on macOS it's kept in the login Keychain
(item `aws-login` / `base-session`). On other platforms it falls back to an
owner-only (`0600`) file at `~/.aws/.aws-login-session.json`. Either way it holds
a temporary STS session token (≈24h), not your static access keys; once it
expires, `aws-role` will fail and you just run `aws-login` again to refresh it.

## Resuming sessions in new tabs

New terminal tabs start without your AWS environment variables. Rather than
forcing another MFA login, `awslogin --restore-session` resumes the
**last-active** identity (the base login or whichever role you last switched
into) from the securely stored session — no MFA required. It prefers the active
session and falls back to the base login if the active one has expired; if both
are gone it exits quietly so a fresh shell stays silent.

Add this to your `~/.zshrc` so every new tab picks up your session automatically
(it only runs when the shell doesn't already have one):

```bash
if [ -z "$AWS_SESSION_TOKEN" ] && command -v awslogin >/dev/null 2>&1; then
    awslogin --restore-session >/dev/null 2>&1
    if [ -f "/tmp/aws-session.json" ]; then
        export AWS_PROFILE=$(jq -r '.ProfileName' /tmp/aws-session.json)
        export AWS_ACCESS_KEY_ID=$(jq -r '.AccessKeyId' /tmp/aws-session.json)
        export AWS_SECRET_ACCESS_KEY=$(jq -r '.SecretAccessKey' /tmp/aws-session.json)
        export AWS_SESSION_TOKEN=$(jq -r '.SessionToken' /tmp/aws-session.json)
        rm /tmp/aws-session.json
    fi
fi
```

Add it to your `~/.zshrc` alongside `aws-login`. An ECR login is always attempted
after switching and skipped silently if ECR isn't reachable:

```bash
aws-role() {
    awslogin --switch-role

    if [ -f "/tmp/aws-session.json" ]; then
        export AWS_PROFILE=$(jq -r '.ProfileName' /tmp/aws-session.json)
        export AWS_ACCESS_KEY_ID=$(jq -r '.AccessKeyId' /tmp/aws-session.json)
        export AWS_SECRET_ACCESS_KEY=$(jq -r '.SecretAccessKey' /tmp/aws-session.json)
        export AWS_SESSION_TOKEN=$(jq -r '.SessionToken' /tmp/aws-session.json)
        rm /tmp/aws-session.json
    fi
}
```

## Development
Use an alternate script

```bash
aws-login-dev() {
    go run /path/to/main.go $1

    if [ -f "/tmp/aws-session.json" ]; then
        export AWS_PROFILE=$(jq -r '.ProfileName' /tmp/aws-session.json)
        export AWS_ACCESS_KEY_ID=$(jq -r '.AccessKeyId' /tmp/aws-session.json)
        export AWS_SECRET_ACCESS_KEY=$(jq -r '.SecretAccessKey' /tmp/aws-session.json)
        export AWS_SESSION_TOKEN=$(jq -r '.SessionToken' /tmp/aws-session.json)
        rm /tmp/aws-session.json
    fi
}
```

## Requirements

- Go 1.25+
- AWS CLI configured
- MFA device
- jq
- 1Password CLI (optional)
