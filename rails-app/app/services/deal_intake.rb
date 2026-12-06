class DealIntake
  Result = Struct.new(:deal, :errors) do
    def success?
      errors.blank?
    end
  end

  def self.call(attrs, region:)
    new(attrs, region: region).call
  end

  def initialize(attrs, region:)
    @attrs = attrs
    @region = region
  end

  def call
    deal = build_deal
    if deal.save
      Result.new(deal, nil)
    else
      Result.new(deal, deal.errors.to_hash)
    end
  rescue ArgumentError, TypeError => e
    Result.new(nil, { base: [e.message] })
  end

  private

  attr_reader :attrs, :region

  def build_deal
    deal = region.deals.build(
      deal_number: attrs[:deal_id],
      vin: attrs[:vin],
      model: attrs[:model],
      new_vehicle: attrs.fetch(:new_vehicle, true),
      price_cents: attrs[:price_cents],
      curb_weight_kg: attrs[:curb_weight_kg],
      delivered_at: Time.iso8601(attrs[:delivery_at].to_s),
      jurisdiction_code: attrs[:delivery_jurisdiction],
      trade_in_cents: attrs[:trade_in_cents],
      lessor_name: attrs.dig(:lessor, :name),
      lienholder_name: attrs.dig(:lienholder, :name),
      lienholder_elt_id: attrs.dig(:lienholder, :elt_id)
    )
    deal.build_buyer(buyer_attributes)
    deal
  end

  def buyer_attributes
    buyer = attrs.fetch(:buyer, {})
    address = buyer.fetch(:address, {})
    {
      kind: buyer[:type],
      full_name: buyer[:name],
      street: address[:street],
      city: address[:city],
      postal_code: buyer[:postal_code] || address[:postal_code],
      county: buyer[:county],
      residence_jurisdiction: buyer[:residence_jurisdiction],
      has_prior_plate: buyer.fetch(:has_prior_plate, false),
      driver_licence_number: buyer[:driver_licence_number]
    }
  end
end
