module Admin
  class DealsController < BaseController
    def index
      @deals = Deal.includes(:buyer, :registration_packet).order(delivered_at: :desc).limit(200)
      @deals = @deals.where(jurisdiction_code: params[:jurisdiction]) if params[:jurisdiction].present?
    end

    def show
      @deal = Deal.includes(:buyer, :co_owners, :submissions, :temp_tags).find_by!(deal_number: params[:id])
      @packet = @deal.registration_packet
    end
  end
end
