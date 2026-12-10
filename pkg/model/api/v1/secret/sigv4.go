// Copyright The Perses Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package secret

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// awsRegionRegexp matches the name of every region of every AWS partition (us-east-1, us-gov-west-1, cn-north-1,
// us-isob-east-1, eu-isoe-west-1, eusc-de-east-1, ...) and nothing that could alter a hostname.
var awsRegionRegexp = regexp.MustCompile(`^[a-z]+(-[a-z0-9]+)+-[0-9]+$`)

// PublicSigV4 is the public struct of SigV4.
// It's used when the API returns a response to a request
type PublicSigV4 struct {
	Region        string `json:"region" yaml:"region"`
	AccessKey     string `json:"accessKey,omitempty" yaml:"accessKey,omitempty"`
	SecretKey     Hidden `json:"secretKey,omitempty" yaml:"secretKey,omitempty"`
	SecretKeyFile string `json:"secretKeyFile,omitempty" yaml:"secretKeyFile,omitempty"`
	RoleARN       string `json:"roleArn,omitempty" yaml:"roleArn,omitempty"`
	ExternalID    string `json:"externalId,omitempty" yaml:"externalId,omitempty"`
	ServiceName   string `json:"serviceName" yaml:"serviceName"`
}

func NewPublicSigV4(s *SigV4) *PublicSigV4 {
	if s == nil {
		return nil
	}
	return &PublicSigV4{
		Region:        s.Region,
		AccessKey:     s.AccessKey,
		SecretKey:     Hidden(s.SecretKey),
		SecretKeyFile: s.SecretKeyFile,
		RoleARN:       s.RoleARN,
		ExternalID:    s.ExternalID,
		ServiceName:   s.ServiceName,
	}
}

// SigV4 is the configuration used to sign the requests with AWS Signature Version 4.
type SigV4 struct {
	// Region is the AWS region of the service (e.g. us-east-1).
	// Only its format is checked, not that the region exists.
	Region string `json:"region" yaml:"region"`
	// AccessKey is the AWS access key ID. It must be set together with SecretKey or SecretKeyFile.
	// When it is empty, the credentials of the Perses server are used (if the administrator allows it).
	AccessKey string `json:"accessKey,omitempty" yaml:"accessKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty" yaml:"secretKey,omitempty"`
	// SecretKeyFile is a path to a file that contains the AWS secret access key
	SecretKeyFile string `json:"secretKeyFile,omitempty" yaml:"secretKeyFile,omitempty"`
	// RoleARN is the ARN of an IAM role to assume to sign the requests.
	RoleARN string `json:"roleArn,omitempty" yaml:"roleArn,omitempty"`
	// ExternalID is the external ID used when assuming the role. It requires RoleARN.
	ExternalID string `json:"externalId,omitempty" yaml:"externalId,omitempty"`
	// ServiceName is the name of the AWS service the requests are signed for (e.g. aps, monitoring).
	ServiceName string `json:"serviceName" yaml:"serviceName"`
}

func (s *SigV4) UnmarshalJSON(data []byte) error {
	var tmp SigV4
	type plain SigV4
	if err := json.Unmarshal(data, (*plain)(&tmp)); err != nil {
		return err
	}
	if err := (&tmp).validate(); err != nil {
		return err
	}
	*s = tmp
	return nil
}

func (s *SigV4) UnmarshalYAML(unmarshal func(any) error) error {
	var tmp SigV4
	type plain SigV4
	if err := unmarshal((*plain)(&tmp)); err != nil {
		return err
	}
	if err := (&tmp).validate(); err != nil {
		return err
	}
	*s = tmp
	return nil
}

// UsesStaticCredentials returns true when the access key is configured in the secret,
// false when the credentials come from the identity of the server.
func (s *SigV4) UsesStaticCredentials() bool {
	return len(s.AccessKey) > 0
}

// GetSecretKey returns the content of SecretKeyFile when it is set, SecretKey otherwise.
func (s *SigV4) GetSecretKey() (string, error) {
	if len(s.SecretKeyFile) > 0 {
		data, err := os.ReadFile(s.SecretKeyFile)
		if err != nil {
			return "", fmt.Errorf("failed to read sigv4 secretKeyFile: %w", err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	return s.SecretKey, nil
}

func (s *SigV4) validate() error {
	if len(s.Region) == 0 {
		return fmt.Errorf("sigv4 region cannot be empty")
	}
	if !awsRegionRegexp.MatchString(s.Region) {
		return fmt.Errorf("sigv4 region %q doesn't have the format of an AWS region (e.g. us-east-1)", s.Region)
	}
	if len(s.ServiceName) == 0 {
		return fmt.Errorf("sigv4 serviceName cannot be empty")
	}
	if len(s.SecretKey) > 0 && len(s.SecretKeyFile) > 0 {
		return fmt.Errorf("at most one of sigv4 secretKey & secretKeyFile must be configured")
	}
	hasSecretKey := len(s.SecretKey) > 0 || len(s.SecretKeyFile) > 0
	if (len(s.AccessKey) > 0) != hasSecretKey {
		return fmt.Errorf("sigv4 accessKey and secretKey/secretKeyFile must be configured together")
	}
	if len(s.ExternalID) > 0 && len(s.RoleARN) == 0 {
		return fmt.Errorf("sigv4 externalId can only be used with roleArn")
	}
	return nil
}
