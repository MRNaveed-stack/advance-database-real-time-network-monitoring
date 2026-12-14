# Terraform infrastructure plan

## Phase 1 modules

- `bootstrap`: encrypted, versioned S3 state bucket with public access blocked and a DynamoDB state-lock table. Names include the AWS account ID to avoid common global-name collisions.
- `network`: single-AZ VPC, public/private subnets, IGW, ARM NAT instance, private default route, and S3 gateway endpoint.
- `security`: role-specific security groups; MongoDB ingress is only from the app group; monitored agents and simulator have no inbound rules. EC2 profiles use SSM and path-limited parameter access.
- `secrets`: KMS key, generated database/JWT/admin/ingestion credentials, and MongoDB CA/server keys stored as SSM SecureStrings.
- `storage`: versioned private artifact and backup buckets with SSE-KMS and lifecycle rules.
- `budget`: USD 80 monthly budget with 50/80/100% email notifications when `ADMIN_EMAIL` is set.

## State and safety

Bootstrap and production configuration currently initialize with `-backend=false` so a local plan can be reviewed before creating the remote state bucket. After an approved bootstrap apply, migrate production state to S3 using the generated bucket and lock-table names. Never apply without explicit user approval. Plan output marks generated secrets sensitive; no secret outputs are defined.

scripts/infra-init.ps1 creates an ignored ackend.tf only after bootstrap has been applied and remote state is selected. The ordinary pre-approval plan uses local state and does not create AWS resources.

