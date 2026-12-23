# Copyright 2026 Tofee authors <https://github.com/tofee-iac/tofee/graphs/contributors>
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

provider "aws" {
  region     = "us-east-1"
  access_key = "test"
  secret_key = "test"

  skip_credentials_validation = true
  skip_metadata_api_check     = true
  skip_requesting_account_id  = true

  s3_use_path_style = true

  endpoints {
    s3 = var.floci_endpoint
  }
}

resource "aws_s3_bucket" "example" {
  bucket = "my-${var.name}-bucket-${var.workspace}"
}

output "bucket_name" {
  value = aws_s3_bucket.example.bucket_domain_name
}

variable "floci_endpoint" {
  type        = string
  description = "Floci S3 endpoint"
  default     = "http://localhost:4566" # Default to the devcontainer instance
}

variable "name" {
  type        = string
  description = "Name of resources"
  default     = "example"
}

variable "workspace" {
  type        = string
  description = "Workspace name, automatically set by Tofee"
}
