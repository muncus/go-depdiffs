// Copyright 2025 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package risk

import "golang.org/x/exp/apidiff"

const RiskUnknown = "unknown"
const RiskLow = "low"
const RiskMedium = "medium"
const RiskHigh = "high"

type UpdateRisk struct {
	Path                string
	CurrentVersion      string
	UpdateVersion       string
	IncompatibleChanges []apidiff.Change
	Risk                string
	Error               error
}
