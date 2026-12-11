// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestObjectValueFromMap(t *testing.T) {
	ctx := context.Background()
	attrTypes := map[string]attr.Type{"a": types.StringType}

	m, mDiags := types.ObjectValueFrom(ctx, attrTypes, map[string]attr.Value{"a": types.StringValue("x")})
	t.Logf("map: value=%v diags=%v", m, mDiags)

	s, sDiags := types.ObjectValueFrom(ctx, attrTypes, &struct {
		A types.String `tfsdk:"a"`
	}{A: types.StringValue("x")})
	t.Logf("struct: value=%v diags=%v", s, sDiags)
}
