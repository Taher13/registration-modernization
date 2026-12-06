module Jurisdictions
  class Fl < Base
    CODE = "FL"

    REGISTRATION_FEE = 4_610
    NEW_PLATE_FEE = 2_810
    EV_FEE = 13_500
    TEMP_TAG_FEE = 250
    WEIGHT_CLASS_FEES = [
      [1_600, "FL_WEIGHT_CLASS_A", 1_450],
      [2_300, "FL_WEIGHT_CLASS_B", 2_725]
    ].freeze
    WEIGHT_CLASS_C = ["FL_WEIGHT_CLASS_C", 4_500].freeze

    COUNTY_SURCHARGE_RATES = {
      "Miami-Dade" => BigDecimal("0.0050"),
      "Broward" => BigDecimal("0.0075"),
      "Hillsborough" => BigDecimal("0.0025"),
      "Orange" => BigDecimal("0.0045"),
      "Duval" => BigDecimal("0.0060"),
      "Pinellas" => BigDecimal("0.0035")
    }.freeze
    DEFAULT_SURCHARGE_RATE = BigDecimal("0.0030")

    TEMP_TAG_DAYS = 30
    LIEN_DUE_DAYS = 30
    SUBMISSION_DUE_DAYS = 30

    def fee_lines
      return [["FL_TEMP_TAG_FEE", TEMP_TAG_FEE]] unless resident?

      lines = [["FL_REGISTRATION_FEE", REGISTRATION_FEE]]
      lines << ["FL_NEW_PLATE_FEE", NEW_PLATE_FEE] unless buyer.has_prior_plate?
      lines << weight_class_fee
      lines << ["FL_EV_FEE", EV_FEE] if deal.ev?
      surcharge = county_surcharge
      lines << ["FL_COUNTY_SURCHARGE", surcharge] if surcharge.positive?
      lines
    end

    def documents_required
      return %w[MCO BILL_OF_SALE HOME_STATE_REGISTRATION_FORMS] unless resident?

      docs = %w[MCO TITLE_APPLICATION BILL_OF_SALE]
      docs << "POWER_OF_ATTORNEY" if deal.business? || deal.lease?
      docs << "LEASE_AGREEMENT" if deal.lease?
      docs
    end

    def warning_codes
      codes = []
      codes << "FL_OUT_OF_STATE_BUYER" unless resident?
      codes << "FL_TRADE_EXCEEDS_PRICE" if deal.trade_in_amount > deal.price_cents
      codes << "FL_SURCHARGE_DEFAULT_RATE" if resident? && !COUNTY_SURCHARGE_RATES.key?(buyer.county)
      codes
    end

    def temp_tag_issue_date
      deal.delivered_at.utc.to_date
    end

    def temp_tag_days
      TEMP_TAG_DAYS
    end

    def lien_required?
      resident? && deal.financed?
    end

    def lien_due_days
      LIEN_DUE_DAYS
    end

    def submission_due_days
      SUBMISSION_DUE_DAYS
    end

    private

    def weight_class_fee
      kg = deal.curb_weight_kg.to_i
      WEIGHT_CLASS_FEES.each do |limit, fee_code, amount|
        return [fee_code, amount] if kg < limit
      end
      WEIGHT_CLASS_C.dup
    end

    def county_surcharge
      taxable_cents = deal.price_cents - deal.trade_in_amount
      return 0 if taxable_cents <= 0

      rate = COUNTY_SURCHARGE_RATES.fetch(buyer.county, DEFAULT_SURCHARGE_RATE)
      dollars = BigDecimal(taxable_cents) / 100
      ((dollars * rate).round(2, :banker) * 100).to_i
    end
  end
end
