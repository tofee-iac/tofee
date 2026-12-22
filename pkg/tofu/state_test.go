/*
 * Copyright 2026 Tofee authors <https://github.com/tofee-iac/tofee/graphs/contributors>
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package tofu

const testStateDocument = `{"version":4,"resources":[
 {"mode":"managed","type":"aws_s3_bucket","name":"example","instances":[
  {"index_key":"east","attributes":{"id":"current"},"custom_field":{"preserved":true}},
  {"index_key":"east","deposed":"old","attributes":{"id":"old"}}]},
 {"module":"module.network","mode":"managed","type":"terraform_data","name":"node","instances":[{"index_key":0,
 	"attributes":{}}]},
 {"mode":"data","type":"aws_region","name":"current","instances":[{"attributes":{}}]}]}`
