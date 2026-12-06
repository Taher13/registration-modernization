require "rails_helper"

RSpec.describe "Deals API", type: :request do
  let!(:west) { DealerRegion.find_or_create_by!(code: "west") { |r| r.name = "West" } }
  let!(:east) { DealerRegion.find_or_create_by!(code: "east") { |r| r.name = "East" } }

  before do
    User.create!(dealer_region: west, email: "west@registrar.example", name: "West", api_token: "west-spec-token")
    User.create!(dealer_region: east, email: "east@registrar.example", name: "East", api_token: "east-spec-token")
    stub_request(:post, %r{\Ahttp://(localhost|mock-dmv|mock-elt|mock-ppsa):400[123]/}).to_return(
      status: 201, body: { tag_number: "TT-SPEC-1", reference: "REF-1" }.to_json,
      headers: { "Content-Type" => "application/json" }
    )
  end

  def headers(token, extra = {})
    { "Authorization" => "Bearer #{token}", "Content-Type" => "application/json" }.merge(extra)
  end

  def create_deal(token = "west-spec-token", attrs = deal_attrs)
    post "/api/v1/deals", params: attrs.to_json, headers: headers(token)
  end

  it "requires a token" do
    post "/api/v1/deals", params: deal_attrs.to_json, headers: { "Content-Type" => "application/json" }
    expect(response).to have_http_status(:unauthorized)
  end

  it "creates a deal in the caller's region" do
    create_deal
    expect(response).to have_http_status(:created)
    expect(response.parsed_body).to include("deal_id" => "CA-SPEC-1", "dealer_region" => "west")
  end

  it "rejects an invalid VIN" do
    create_deal("west-spec-token", deal_attrs("vin" => "BAD"))
    expect(response).to have_http_status(:unprocessable_entity)
  end

  it "hides a deal from another region" do
    create_deal
    get "/api/v1/deals/CA-SPEC-1", headers: headers("east-spec-token")
    expect(response).to have_http_status(:not_found)
  end

  it "prepares the packet once and sends each submission once" do
    create_deal
    post "/api/v1/deals/CA-SPEC-1/registration", headers: headers("west-spec-token", "X-Fake-Now" => "2025-03-05T18:00:00Z")
    expect(response).to have_http_status(:created)
    expect(response.parsed_body).to include("jurisdiction" => "CA", "total_cents" => 55_609, "submission_due_on" => "2025-03-23")

    post "/api/v1/deals/CA-SPEC-1/registration", headers: headers("west-spec-token")
    expect(response).to have_http_status(:ok)
    expect(a_request(:post, "#{Rails.configuration.x.mock_dmv_url}/registrations")).to have_been_made.once
    expect(a_request(:post, "#{Rails.configuration.x.mock_dmv_url}/temp-tags")).to have_been_made.once

    get "/api/v1/deals/CA-SPEC-1/packet", headers: headers("west-spec-token")
    expect(response.parsed_body.dig("temp_tag", "expires_on")).to eq("2025-06-01")
  end

  it "rejects an unparseable X-Fake-Now" do
    create_deal
    post "/api/v1/deals/CA-SPEC-1/registration", headers: headers("west-spec-token", "X-Fake-Now" => "yesterday")
    expect(response).to have_http_status(:bad_request)
  end
end
