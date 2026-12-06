class Buyer < ApplicationRecord
  KINDS = %w[individual business lease].freeze

  belongs_to :deal

  validates :kind, inclusion: { in: KINDS }
  validates :full_name, presence: true

  before_save :normalize_postal_code

  def individual?
    kind == "individual"
  end

  def business?
    kind == "business"
  end

  def lease?
    kind == "lease"
  end

  def needs_driver_licence?
    !business?
  end

  def masked_licence
    return "" if driver_licence_number.blank?

    "#{'*' * (driver_licence_number.length - 3)}#{driver_licence_number[-3..]}"
  end

  private

  def normalize_postal_code
    self.postal_code = postal_code.to_s.strip.upcase.presence
  end
end
