require "rails_helper"

RSpec.describe "Jurisdiction rules" do
  describe "CA" do
    it "adds the late penalty after the submission deadline" do
      expect(fee_codes(prepared({}, now: "2025-04-20T18:00:00Z"))).to include("CA_LATE_PENALTY")
      expect(fee_codes(prepared)).not_to include("CA_LATE_PENALTY")
    end

    it "rejects a used vehicle and sends nothing" do
      result = prepared({ "new_vehicle" => false })
      expect(result.dig("packet", "rejections")).to include("REJ_USED_VEHICLE")
      expect(result["submissions"]).to be_empty
    end
  end

  describe "FL" do
    let(:fl) do
      { "deal_id" => "FL-SPEC-1", "delivery_jurisdiction" => "FL",
        "buyer" => { "county" => "Broward", "residence_jurisdiction" => "FL", "address" => { "postal_code" => "33301" } } }
    end

    it "charges the new plate fee only without a prior plate" do
      expect(fee_codes(prepared(fl))).to include("FL_REGISTRATION_FEE", "FL_NEW_PLATE_FEE")
      expect(fee_codes(prepared(fl.deep_merge("buyer" => { "has_prior_plate" => true })))).not_to include("FL_NEW_PLATE_FEE")
    end

    it "charges a nonresident only the temporary tag fee" do
      expect(fee_codes(prepared(fl.deep_merge("buyer" => { "residence_jurisdiction" => "GA" })))).to eq(["FL_TEMP_TAG_FEE"])
    end
  end

  describe "WA" do
    let(:wa) do
      { "deal_id" => "WA-SPEC-1", "delivery_jurisdiction" => "WA",
        "buyer" => { "county" => "King", "residence_jurisdiction" => "WA", "address" => { "postal_code" => "98101" } } }
    end

    it "warns about transit-district ZIPs and nonresident buyers" do
      expect(prepared(wa).dig("packet", "warnings")).to include("WA_TRANSIT_DISTRICT")
      expect(prepared(wa.deep_merge("buyer" => { "residence_jurisdiction" => "OR" })).dig("packet", "warnings")).to include("WA_NONRESIDENT_BUYER")
    end

    it "skips the plate fee for a prior plate" do
      expect(fee_codes(prepared(wa.deep_merge("buyer" => { "has_prior_plate" => true })))).not_to include("WA_PLATE_FEE")
    end
  end

  describe "ON" do
    let(:on) do
      { "deal_id" => "ON-SPEC-1", "delivery_jurisdiction" => "ON",
        "buyer" => { "county" => nil, "residence_jurisdiction" => "ON", "address" => { "postal_code" => "M5V 2T6" } } }
    end

    it "prices in CAD with the permit and plate fees" do
      result = prepared(on)
      expect(result.dig("packet", "currency")).to eq("CAD")
      expect(fee_codes(result)).to include("ON_VEHICLE_PERMIT_FEE", "ON_PLATE_FEE")
    end

    it "rejects an invalid postal code for a resident" do
      expect(prepared(on.deep_merge("buyer" => { "address" => { "postal_code" => "12345" } })).dig("packet", "rejections"))
        .to include("ON_INVALID_POSTAL_CODE")
    end
  end
end
