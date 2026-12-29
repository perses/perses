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

package common

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"gopkg.in/yaml.v3"
)

// validUnits lists every unit string the package exports as a legal Format
// unit. Format.validate must accept all of them; keeping this list next to the
// switch guards against a newly-added constant being forgotten in validate.
var validUnits = []string{
	string(NanoSecondsUnit), string(MicroSecondsUnit), string(MilliSecondsUnit), string(SecondsUnit),
	string(MinutesUnit), string(HoursUnit), string(DaysUnit), string(WeeksUnit), string(MonthsUnit), string(YearsUnit),
	string(PercentUnit), string(PercentDecimalUnit),
	DecimalUnit,
	string(BinaryBitsUnit), string(DecimalBitsUnit), string(BinaryBytesUnit), string(DecimalBytesUnit),
	string(BitsPerSecondsUnit), string(BitsDecPerSecondsUnit), string(BytesPerSecondsUnit), string(BytesDecPerSecondsUnit),
	string(CountsPerSecondsUnit), string(EventsPerSecondsUnit), string(MessagesPerSecondsUnit), string(OpsPerSecondsUnit),
	string(PacketsPerSecondsUnit), string(ReadsPerSecondsUnit), string(RecordsPerSecondsUnit), string(RequestsPerSecondsUnit),
	string(RowsPerSecondsUnit), string(WritesPerSecondsUnit),
	string(AustralianDollarUnit), string(CanadianDollarUnit), string(SwissFrancUnit), string(RenminbiUnit),
	string(EuroUnit), string(PoundUnit), string(HongKongDollarUnit), string(IndianRupeeUniit), string(YenUnit),
	string(SouthKoreanWonUnit), string(NorwegianKroneUnit), string(NewZealandDollarUnit), string(SwedishKronaDollarUnit),
	string(SingaporeDollarUnit), string(USDollarUnit),
	string(CelsiusUnit), string(FahrenheitUnit),
	string(WattsUnit), string(VoltAmperesReactiveUnit), string(VoltAmperesUnit),
	string(WattHoursUnit), string(VoltAmpereReactiveHoursUnit), string(VoltAmpereHoursUnit),
	string(AmpereHoursUnit), string(OhmsUnit), string(VoltsUnit),
	string(AmperesUnit), string(HertzUnit),
	string(DatetimeISOUnit), string(DatetimeUSUnit), string(DatetimeLocalUnit), string(DateISOUnit), string(DateUSUnit), string(DateLocalUnit),
	string(TimeLocalUnit), string(TimeISOUnit), string(TimeUSUnit), string(RelativeTimeUnit), string(UnixTimestampUnit), string(UnixTimestampMsUnit),
}

func TestFormatUnmarshalJSONValidUnits(t *testing.T) {
	for _, unit := range validUnits {
		t.Run(unit, func(t *testing.T) {
			var f Format
			err := json.Unmarshal([]byte(`{"unit":"`+unit+`"}`), &f)
			assert.NoError(t, err)
			if assert.NotNil(t, f.Unit) {
				assert.Equal(t, unit, *f.Unit)
			}
		})
	}
}

func TestFormatUnmarshal(t *testing.T) {
	// Use wire values independent of the Go constants to catch spelling errors.
	units := []string{
		"bits", "decbits", "sek", "sgd", "usd", "celsius", "fahrenheit",
		"datetime-iso", "unix-timestamp",
		"watts", "volt-amperes-reactive", "volt-amperes", "watt-hours",
		"volt-ampere-reactive-hours", "volt-ampere-hours", "ampere-hours",
		"ohms", "volts", "amperes", "hertz",
	}

	// JSON objects are also valid YAML flow mappings.
	for name, unmarshal := range map[string]func([]byte, any) error{
		"JSON": json.Unmarshal,
		"YAML": yaml.Unmarshal,
	} {
		for _, unit := range units {
			t.Run(name+"/"+unit, func(t *testing.T) {
				var f Format
				err := unmarshal([]byte(`{"unit":"`+unit+`"}`), &f)
				assert.NoError(t, err)
				assert.Equal(t, &unit, f.Unit)
			})
		}
		t.Run(name+"/no unit", func(t *testing.T) {
			var f Format
			assert.NoError(t, unmarshal([]byte(`{"decimalPlaces":2}`), &f))
			assert.Nil(t, f.Unit)
		})
		t.Run(name+"/unknown unit", func(t *testing.T) {
			var f Format
			err := unmarshal([]byte(`{"unit":"not-a-unit"}`), &f)
			assert.ErrorContains(t, err, "unknown format")
		})
	}
}
