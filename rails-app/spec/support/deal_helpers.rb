require "characterization"

module DealHelpers
  def deal_attrs(overrides = {})
    {
      "deal_id" => "CA-SPEC-1",
      "vin" => "ZZZ1A2B3C4D5E6F78",
      "model" => "Sable",
      "new_vehicle" => true,
      "price_cents" => 5_432_150,
      "curb_weight_kg" => 2_100,
      "delivery_at" => "2025-03-04T05:12:00Z",
      "delivery_jurisdiction" => "CA",
      "buyer" => {
        "type" => "individual",
        "name" => "Ada Quill",
        "address" => { "street" => "1 Elm Row", "city" => "Lakeview", "postal_code" => "94601" },
        "county" => "Alameda",
        "residence_jurisdiction" => "CA",
        "has_prior_plate" => false,
        "driver_licence_number" => "D1234567"
      }
    }.deep_merge(overrides)
  end

  def prepared(overrides = {}, now: "2025-03-05T18:00:00Z")
    Characterization.run(deal_attrs(overrides).merge("fake_now" => now))
  end

  def fee_codes(result)
    result.fetch("packet").fetch("fees").map { |f| f["code"] }
  end
end

RSpec.configure { |config| config.include DealHelpers }
