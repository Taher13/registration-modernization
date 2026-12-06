class Deal < ApplicationRecord
  VIN_FORMAT = /\A[A-HJ-NPR-Z0-9]{17}\z/
  STATUSES = %w[delivered registration_prepared submitted].freeze

  belongs_to :dealer_region
  has_one :buyer, dependent: :destroy, autosave: true
  has_many :co_owners, -> { order(:position) }, dependent: :destroy
  has_one :registration_packet, dependent: :destroy
  has_many :submissions, dependent: :destroy
  has_many :temp_tags, -> { order(:created_at) }, dependent: :destroy

  validates :deal_number, presence: true, uniqueness: true
  validates :vin, format: { with: VIN_FORMAT }
  validates :model, :delivered_at, presence: true
  validates :price_cents, numericality: { greater_than: 0 }
  validates :jurisdiction_code, inclusion: { in: ->(_) { Jurisdictions.supported_codes } }
  validates :status, inclusion: { in: STATUSES }
  validates :buyer, presence: true

  before_validation :normalize_identifiers
  after_create :log_delivery

  delegate :code, to: :dealer_region, prefix: true

  scope :delivered_between, ->(from, to) { where(delivered_at: from..to) }

  def to_param
    deal_number
  end

  def financed?
    lienholder_name.present?
  end

  def lease?
    buyer&.kind == "lease"
  end

  def business?
    buyer&.kind == "business"
  end

  def powertrain
    VehicleCatalog.powertrain_for(model)
  end

  def ev?
    powertrain == "ev"
  end

  def plug_in_hybrid?
    powertrain == "phev"
  end

  def trade_in_amount
    trade_in_cents.to_i
  end

  def registration_prepared?
    registration_packet.present?
  end

  def owner_names
    names = lease? ? [lessor_name] : [buyer.full_name]
    names + co_owners.map(&:full_name)
  end

  def rules
    @rules ||= Jurisdictions.for(jurisdiction_code).new(self)
  end

  def as_api_json
    {
      deal_id: deal_number,
      status: status,
      delivery_jurisdiction: jurisdiction_code,
      dealer_region: dealer_region_code,
      vin: vin,
      model: model,
      delivery_at: delivered_at.utc.iso8601,
      co_owners: co_owners.map(&:full_name)
    }
  end

  private

  def normalize_identifiers
    self.vin = vin.to_s.strip.upcase
    self.jurisdiction_code = jurisdiction_code.to_s.strip.upcase
  end

  def log_delivery
    Rails.logger.info("deal #{deal_number} recorded for #{jurisdiction_code} by region #{dealer_region_code}")
  end
end
