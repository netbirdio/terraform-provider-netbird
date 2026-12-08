// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	netbird "github.com/netbirdio/netbird/shared/management/client/rest"
	"github.com/netbirdio/netbird/shared/management/http/api"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &Group{}
var _ resource.ResourceWithImportState = &Group{}

func NewGroup() resource.Resource {
	return &Group{}
}

// Group defines the resource implementation.
type Group struct {
	client *netbird.Client
}

// GroupModel describes the resource data model.
type GroupModel struct {
	Id        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	Peers     types.List   `tfsdk:"peers"`
	Resources types.List   `tfsdk:"resources"`
	Issued    types.String `tfsdk:"issued"`
}

func (r *Group) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_group"
}

func (r *Group) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Create and assign Groups",
		MarkdownDescription: "Create and assign Groups, see [NetBird Docs](https://docs.netbird.io/how-to/manage-network-access#groups) for more information.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Group ID",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Group name identifier",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"issued": schema.StringAttribute{
				MarkdownDescription: "Group issued by",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"peers": schema.ListAttribute{
				MarkdownDescription: "IDs of the peers in the group. When set, the group holds exactly these peers and any other is removed on the next apply. When left out, the peers the group has are kept, so membership can be managed elsewhere. A list that is left out is unknown during a plan that changes the group, so it can't be used in `count` or `for_each` in that plan.",
				ElementType:         types.StringType,
				Computed:            true,
				Optional:            true,
				Validators:          []validator.List{listvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1))},
			},
			"resources": schema.ListAttribute{
				MarkdownDescription: "IDs of the network resources in the group. When set, the group holds exactly these resources and any other is detached on the next apply. When left out, the resources the group has are kept, so they can be attached elsewhere, for example with the `groups` attribute of `netbird_network_resource`. A list that is left out is unknown during a plan that changes the group, so it can't be used in `count` or `for_each` in that plan.",
				ElementType:         types.StringType,
				Computed:            true,
				Optional:            true,
				Validators:          []validator.List{listvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1))},
			},
		},
	}
}

func (r *Group) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*netbird.Client)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *netbird.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = client
}

func groupAPIToTerraform(ctx context.Context, group *api.Group, data *GroupModel) diag.Diagnostics {
	var ret diag.Diagnostics
	data.Id = types.StringValue(group.Id)
	data.Name = types.StringValue(group.Name)
	data.Issued = types.StringPointerValue((*string)(group.Issued))
	peers := make([]string, len(group.Peers))
	for i, v := range group.Peers {
		peers[i] = v.Id
	}
	l, diag := sortedStringList(ctx, data.Peers, peers)
	ret.Append(diag...)
	data.Peers = l
	resources := make([]string, len(group.Resources))
	for i, j := range group.Resources {
		resources[i] = j.Id
	}
	l, diag = sortedStringList(ctx, data.Resources, resources)
	ret.Append(diag...)
	data.Resources = l
	return ret
}

// groupRequestResources turns the planned resource IDs into the id and type pairs the
// API wants. The server detaches every resource when the field is omitted, so a plan
// without a value resends the current list instead of leaving it out.
func (r *Group) groupRequestResources(ctx context.Context, planned types.List, current []api.Resource) (*[]api.Resource, diag.Diagnostics) {
	var ret diag.Diagnostics

	if planned.IsNull() || planned.IsUnknown() {
		if current == nil {
			return nil, ret
		}
		return &current, ret
	}

	var ids []string
	ret.Append(planned.ElementsAs(ctx, &ids, false)...)
	if ret.HasError() {
		return nil, ret
	}

	resourceTypes := make(map[string]api.ResourceType, len(current))
	for _, res := range current {
		resourceTypes[res.Id] = res.Type
	}

	if !allResourceTypesKnown(ids, resourceTypes) {
		if err := r.addNetworkResourceTypes(ctx, ids, resourceTypes); err != nil {
			ret.AddError("Error listing network resources", err.Error())
			return nil, ret
		}
	}

	resources := make([]api.Resource, 0, len(ids))
	for _, id := range ids {
		resourceType, ok := resourceTypes[id]
		if !ok {
			ret.AddError("Unknown network resource", fmt.Sprintf("Network resource %q was not found.", id))
			return nil, ret
		}
		resources = append(resources, api.Resource{Id: id, Type: resourceType})
	}
	return &resources, ret
}

// addNetworkResourceTypes scans networks until every ID has a type, so an error on a
// network listed after that point can't fail the request.
func (r *Group) addNetworkResourceTypes(ctx context.Context, ids []string, resourceTypes map[string]api.ResourceType) error {
	networks, err := r.client.Networks.List(ctx)
	if err != nil {
		return fmt.Errorf("list networks: %w", err)
	}
	for _, network := range networks {
		networkResources, err := r.client.Networks.Resources(network.Id).List(ctx)
		if err != nil {
			return fmt.Errorf("list resources of network %s: %w", network.Id, err)
		}
		for _, res := range networkResources {
			resourceTypes[res.Id] = api.ResourceType(res.Type)
		}
		if allResourceTypesKnown(ids, resourceTypes) {
			return nil
		}
	}
	return nil
}

func allResourceTypesKnown(ids []string, resourceTypes map[string]api.ResourceType) bool {
	for _, id := range ids {
		if _, ok := resourceTypes[id]; !ok {
			return false
		}
	}
	return true
}

func (r *Group) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data GroupModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	resources, diags := r.groupRequestResources(ctx, data.Resources, nil)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	groupReq := api.GroupRequest{
		Name:      data.Name.ValueString(),
		Peers:     stringListDefaultPointer(ctx, data.Peers, nil),
		Resources: resources,
	}

	group, err := r.client.Groups.Create(ctx, groupReq)
	if err != nil {
		resp.Diagnostics.AddError("Error creating group", err.Error())
		return
	}

	resp.Diagnostics.Append(groupAPIToTerraform(ctx, group, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *Group) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data GroupModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	group, err := r.client.Groups.Get(ctx, data.Id.ValueString())
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			resp.State.RemoveResource(ctx)
			return
		} else {
			resp.Diagnostics.AddError("Error getting Group", err.Error())
		}
		return
	}

	resp.Diagnostics.Append(groupAPIToTerraform(ctx, group, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *Group) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data GroupModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if data.Id.ValueString() == "" {
		r.Create(ctx, resource.CreateRequest{Config: req.Config, Plan: req.Plan, ProviderMeta: req.ProviderMeta}, (*resource.CreateResponse)(resp))
		return
	}

	// The live group already knows the types of its resources, which spares a scan of
	// every network on the common update that leaves them unchanged.
	currentGroup, err := r.client.Groups.Get(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error getting Group", err.Error())
		return
	}

	resources, diags := r.groupRequestResources(ctx, data.Resources, currentGroup.Resources)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The server replaces the whole peer list, so a plan without a value resends the
	// group's current peers. State may be older than the group: sending it back would
	// undo every change made elsewhere since the last refresh.
	currentPeers := make([]string, len(currentGroup.Peers))
	for i, p := range currentGroup.Peers {
		currentPeers[i] = p.Id
	}
	groupReq := api.GroupRequest{
		Name:      data.Name.ValueString(),
		Peers:     stringListDefaultPointer(ctx, data.Peers, &currentPeers),
		Resources: resources,
	}

	group, err := r.client.Groups.Update(ctx, data.Id.ValueString(), groupReq)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Group", err.Error())
		return
	}

	resp.Diagnostics.Append(groupAPIToTerraform(ctx, group, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *Group) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data GroupModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.Groups.Delete(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error deleting Group", err.Error())
	}
}

func (r *Group) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
